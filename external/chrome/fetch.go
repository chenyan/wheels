package chrome

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
	"github.com/go-rod/stealth"
)

const (
	MaxRetries = 3
)

var (
	Sleep            = 1 * time.Second
	SleepWaitCaptcha = 5 * time.Second
	Verbose          = false
	Timeout          = 15 * time.Second
)

// 环境变量（可选，用于降低被识别为自动化/机器人的概率）：
//   - CHROME_FETCH_USER_DATA_DIR：持久化浏览器配置目录（Cookie/登录态）；设置后不会在退出时删除目录。
//   - CHROME_FETCH_PROXY：Chrome 代理，如 http://127.0.0.1:7890（与站点 IP/风控强相关时往往必需）。
//   - CHROME_FETCH_VIEWPORT：视口，如 1920x1080；默认 1920x1080。
//   - CHROME_FETCH_LANG：如 en-US,en（对应 --lang）。
// 仍可能被目标站策略拦截；无头模式比有头更容易被拦，调试时可使用 headless=false。

func Fetch(nav string, headless bool) (string, error) {
	nav = strings.TrimSpace(nav)
	if nav == "" {
		return "", errors.New("empty nav url")
	}

	profileDir, removeProfile, err := resolveUserDataDir()
	if err != nil {
		return "", err
	}
	if removeProfile {
		defer os.RemoveAll(profileDir)
	}

	// Include captcha polling window in total budget, otherwise the context can
	// be canceled before we get a chance to read already-rendered content.
	totalTimeout := Timeout + (SleepWaitCaptcha * MaxRetries)
	ctx, cancel := context.WithTimeout(context.Background(), totalTimeout)
	defer cancel()

	l := launcher.New().NoSandbox(true).UserDataDir(profileDir)
	if headless {
		// 新版 headless 比旧版更不易被识别为 HeadlessChrome（见 Chrome new headless 文档）。
		l = l.HeadlessNew(true)
	} else {
		l = l.Headless(false)
	}
	l = l.
		Set("disable-infobars").
		Set("excludeSwitches", "enable-automation").
		Set("disable-background-networking").
		Set("disable-background-timer-throttling").
		Set("disable-backgrounding-occluded-windows").
		Set("disable-breakpad").
		Set("disable-client-side-phishing-detection").
		Set("disable-default-apps").
		Set("disable-dev-shm-usage").
		Set("disable-extensions").
		Set("disable-features", "site-per-process,TranslateUI,BlinkGenPropertyTrees").
		Set("disable-hang-monitor").
		Set("disable-ipc-flooding-protection").
		Set("disable-popup-blocking").
		Set("disable-prompt-on-repost").
		Set("disable-renderer-backgrounding").
		Set("disable-sync").
		Set("force-color-profile", "srgb").
		Set("metrics-recording-only").
		Set("safebrowsing-disable-auto-update").
		Set("password-store", "basic").
		Set("use-mock-keychain").
		Set("user-agent", `Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36`)
	// Rod 默认会带 enable-automation，会显著增加被识别概率；必须关闭。
	l = l.Delete("enable-automation")
	if lang := strings.TrimSpace(os.Getenv("CHROME_FETCH_LANG")); lang != "" {
		l = l.Set("lang", lang)
	}
	if px := strings.TrimSpace(os.Getenv("CHROME_FETCH_PROXY")); px != "" {
		l = l.Proxy(px)
	}
	if execPath := findChromeExecPath(); execPath != "" {
		l = l.Bin(execPath)
	}
	controlURL, err := l.Launch()
	if err != nil {
		return "", err
	}
	defer l.Cleanup()

	browser := rod.New().ControlURL(controlURL).Context(ctx)
	if Verbose {
		browser = browser.Trace(true)
		log.Printf("rod browser launched")
	}
	if err := browser.Connect(); err != nil {
		return "", err
	}
	defer browser.Close()

	page, err := stealth.Page(browser)
	if err != nil {
		return "", err
	}
	defer page.Close()

	vw, vh := viewportFromEnv()
	if err := page.SetViewport(&proto.EmulationSetDeviceMetricsOverride{
		Width:             vw,
		Height:            vh,
		DeviceScaleFactor: 1,
		Mobile:            false,
	}); err != nil {
		return "", err
	}

	if err := page.Navigate(nav); err != nil {
		return "", err
	}

	waitErr := error(nil)
	if strings.Contains(nav, "x.com") || strings.Contains(nav, "twitter.com") {
		if _, err := page.Timeout(Timeout).Element(`article[data-testid="tweet"]`); err != nil {
			waitErr = err
		}
	} else if _, err := page.Timeout(Timeout).Element("html"); err != nil {
		waitErr = err
	}

	time.Sleep(Sleep)

	title, body, err := readPageSnapshot(page)
	if err != nil {
		return "", err
	}
	if waitErr != nil {
		// Page can already be visible while a strict selector wait times out.
		// Keep the fetched content if present instead of failing the whole fetch.
		if Verbose {
			log.Printf("selector wait timeout, continue with snapshot: %v", waitErr)
		}
		if strings.TrimSpace(body) == "" {
			return "", waitErr
		}
	}

	i := 0
	// If the page is a bot-check/captcha page, keep the window open and poll until cleared.
	for isBotChallenge(title, body) && i < MaxRetries {
		i++
		if Verbose {
			log.Printf("bot verification detected (title=%q). Please complete verification in the opened Chrome window...", title)
		}
		time.Sleep(SleepWaitCaptcha)
		title, body, err = readPageSnapshot(page)
		if err != nil {
			return "", err
		}
	}

	return body, nil
}

func resolveUserDataDir() (dir string, removeOnExit bool, err error) {
	// persistent profile: reuse cookies / login state across runs
	if p := strings.TrimSpace(os.Getenv("CHROME_FETCH_USER_DATA_DIR")); p != "" {
		if err := os.MkdirAll(p, 0o700); err != nil {
			return "", false, err
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return "", false, err
		}
		return abs, false, nil
	}
	dir, err = os.MkdirTemp("", "rod-fetch-profile-*")
	if err != nil {
		return "", false, err
	}
	return dir, true, nil
}

func viewportFromEnv() (int, int) {
	const defW, defH = 1920, 1080
	s := strings.TrimSpace(os.Getenv("CHROME_FETCH_VIEWPORT"))
	if s == "" {
		return defW, defH
	}
	parts := strings.SplitN(s, "x", 2)
	if len(parts) != 2 {
		return defW, defH
	}
	w, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || w <= 0 || h <= 0 {
		return defW, defH
	}
	return w, h
}

func readPageSnapshot(page *rod.Page) (string, string, error) {
	var title string
	if titleEl, err := page.Timeout(2 * time.Second).Element("title"); err == nil {
		if t, err := titleEl.Text(); err == nil {
			title = t
		}
	}
	body, err := page.HTML()
	if err != nil {
		return "", "", err
	}
	return title, body, nil
}

func isBotChallenge(title, body string) bool {
	t := strings.ToLower(title)
	h := strings.ToLower(body)

	// Cloudflare / common "checking your browser" pages
	if strings.Contains(t, "just a moment") ||
		strings.Contains(h, "checking your browser") ||
		strings.Contains(h, "cf-challenge") ||
		strings.Contains(h, "cf-turnstile") ||
		strings.Contains(h, "cloudflare") && strings.Contains(h, "attention required") {
		return true
	}

	// Generic "verify you are human" / captcha pages
	if strings.Contains(h, "verify you are human") ||
		strings.Contains(h, "unusual traffic") ||
		strings.Contains(h, "captcha") ||
		strings.Contains(h, "hcaptcha") ||
		strings.Contains(h, "g-recaptcha") ||
		strings.Contains(h, "recaptcha") {
		return true
	}

	// cloudflare bot detection
	if strings.Contains(h, "cloudflare") && (strings.Contains(h, "verify you are human") || strings.Contains(h, "验证您是否是真人")) {
		return true
	}

	// // Some sites render a placeholder telling JS is required.
	// if strings.Contains(h, "enable javascript") ||
	// 	strings.Contains(h, "please enable javascript") ||
	// 	strings.Contains(h, "javascript is disabled") {
	// 	return true
	// }

	return false
}

func findChromeExecPath() string {
	// Allow override.
	if p := strings.TrimSpace(os.Getenv("CHROME_PATH")); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}

	// macOS common locations
	candidates := []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Google Chrome Canary.app/Contents/MacOS/Google Chrome Canary",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}

	// Fallback: try a cached playwright chromium (common in this repo tooling).
	home, _ := os.UserHomeDir()
	if home != "" {
		p := filepath.Join(home, "Library", "Caches", "ms-playwright")
		entries, err := os.ReadDir(p)
		if err == nil {
			for _, e := range entries {
				// e.g. chromium-xxxx or chromium_headless_shell-xxxx
				if !e.IsDir() || !strings.Contains(e.Name(), "chromium") {
					continue
				}
				candidate := filepath.Join(p, e.Name(), "chrome-mac", "Chromium.app", "Contents", "MacOS", "Chromium")
				if _, err := os.Stat(candidate); err == nil {
					return candidate
				}
			}
		}
	}

	return ""
}
