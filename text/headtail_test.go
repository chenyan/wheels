package text

import "testing"

const (
	multiLines = `  42246 282624 419390384 /Applications/iTerm.app/Contents/MacOS/iTerm2
  27922 247856 1867158176 /Applications/Cursor.app/Contents/Frameworks/Cursor Helper (Renderer).app/Contents/MacOS/Cursor Helper (Renderer) --type=renderer --user-data-dir=/Users/cy/Library/Application Support/Cursor --standard-schemes=vscode-webview,vscode-file --enable-sandbox --secure-schemes=vscode-webview,vscode-file,sentry-ipc --bypasscsp-schemes=sentry-ipc --cors-schemes=vscode-webview,vscode-file,sentry-ipc --fetch-schemes=vscode-webview,vscode-file,sentry-ipc --service-worker-schemes=vscode-webview --code-cache-schemes=vscode-webview,vscode-file --app-path=/Applications/Cursor.app/Contents/Resources/app --enable-sandbox --enable-blink-features=HighlightAPI --force-gpu-mem-available-mb=1024 --disable-blink-features=FontMatchingCTMigration,StandardizedBrowserZoom, --lang=zh-CN --num-raster-threads=4 --enable-zero-copy --enable-gpu-memory-buffer-compositor-resources --enable-main-frame-before-activation --renderer-client-id=4 --time-ticks-at-unix-epoch=-1760558968488524 --launch-time-ticks=10265146171782 --shared-files --field-trial-handle=1718379636,r,3972607016722624773,6353535322210048482,262144 --enable-features=DocumentPolicyIncludeJSCallStacksInCrashReports,PdfUseShowSaveFilePicker,ScreenCaptureKitPickerScreen,ScreenCaptureKitStreamPickerSonoma --disable-features=CalculateNativeWinOcclusion,LocalNetworkAccessChecks,MacWebContentsOcclusion,ScreenAIOCREnabled,SpareRendererForSitePerProcess,TimeoutHangingVideoCaptureStarts,TraceSiteInstanceGetProcessCreation --variations-seed-version --trace-process-track-uuid=3190708990060038890 --vscode-window-config=vscode:3ec3a572-eaf7-4f29-b1f2-9e374c6a3cfd --seatbelt-client=65
  68444 218544 512646672 /Applications/Google Chrome.app/Contents/MacOS/Google Chrome --origin-trial-disabled-features=CanvasTextNg|WebAssemblyCustomDescriptors --restart --restart
  24538 216208 413967616 /Users/cy/go/bin/gopls
  341 166656 437252864 /System/Library/Frameworks/CoreServices.framework/Frameworks/Metadata.framework/Versions/A/Support/mds_stores
  27925 160464 1867169728 /Applications/Cursor.app/Contents/Frameworks/Cursor Helper (Renderer).app/Contents/MacOS/Cursor Helper (Renderer) --type=renderer --user-data-dir=/Users/cy/Library/Application Support/Cursor --standard-schemes=vscode-webview,vscode-file --enable-sandbox --secure-schemes=vscode-webview,vscode-file,sentry-ipc --bypasscsp-schemes=sentry-ipc --cors-schemes=vscode-webview,vscode-file,sentry-ipc --fetch-schemes=vscode-webview,vscode-file,sentry-ipc --service-worker-schemes=vscode-webview --code-cache-schemes=vscode-webview,vscode-file --app-path=/Applications/Cursor.app/Contents/Resources/app --enable-sandbox --enable-blink-features=HighlightAPI --force-gpu-mem-available-mb=1024 --disable-blink-features=FontMatchingCTMigration,StandardizedBrowserZoom, --lang=zh-CN --num-raster-threads=4 --enable-zero-copy --enable-gpu-memory-buffer-compositor-resources --enable-main-frame-before-activation --renderer-client-id=7 --time-ticks-at-unix-epoch=-1760558968488524 --launch-time-ticks=10265146205592 --shared-files --field-trial-handle=1718379636,r,3972607016722624773,6353535322210048482,262144 --enable-features=DocumentPolicyIncludeJSCallStacksInCrashReports,PdfUseShowSaveFilePicker,ScreenCaptureKitPickerScreen,ScreenCaptureKitStreamPickerSonoma --disable-features=CalculateNativeWinOcclusion,LocalNetworkAccessChecks,MacWebContentsOcclusion,ScreenAIOCREnabled,SpareRendererForSitePerProcess,TimeoutHangingVideoCaptureStarts,TraceSiteInstanceGetProcessCreation --variations-seed-version --trace-process-track-uuid=3190708992871164437 --vscode-window-config=vscode:98573b3f-e97e-487a-9e0b-155d5b0a5b03 --seatbelt-client=65
  27924 154192 1870587936 /Applications/Cursor.app/Contents/Frameworks/Cursor Helper (Renderer).app/Contents/MacOS/Cursor Helper (Renderer) --type=renderer --user-data-dir=/Users/cy/Library/Application Support/Cursor --standard-schemes=vscode-webview,vscode-file --enable-sandbox --secure-schemes=vscode-webview,vscode-file,sentry-ipc --bypasscsp-schemes=sentry-ipc --cors-schemes=vscode-webview,vscode-file,sentry-ipc --fetch-schemes=vscode-webview,vscode-file,sentry-ipc --service-worker-schemes=vscode-webview --code-cache-schemes=vscode-webview,vscode-file --app-path=/Applications/Cursor.app/Contents/Resources/app --enable-sandbox --enable-blink-features=HighlightAPI --force-gpu-mem-available-mb=1024 --disable-blink-features=FontMatchingCTMigration,StandardizedBrowserZoom, --lang=zh-CN --num-raster-threads=4 --enable-zero-copy --enable-gpu-memory-buffer-compositor-resources --enable-main-frame-before-activation --renderer-client-id=6 --time-ticks-at-unix-epoch=-1760558968488524 --launch-time-ticks=10265146197020 --shared-files --field-trial-handle=1718379636,r,3972607016722624773,6353535322210048482,262144 --enable-features=DocumentPolicyIncludeJSCallStacksInCrashReports,PdfUseShowSaveFilePicker,ScreenCaptureKitPickerScreen,ScreenCaptureKitStreamPickerSonoma --disable-features=CalculateNativeWinOcclusion,LocalNetworkAccessChecks,MacWebContentsOcclusion,ScreenAIOCREnabled,SpareRendererForSitePerProcess,TimeoutHangingVideoCaptureStarts,TraceSiteInstanceGetProcessCreation --variations-seed-version --trace-process-track-uuid=3190708991934122588 --vscode-window-config=vscode:1144f608-5a4a-45a8-a6ad-a01a8f108520 --seatbelt-client=65
  181 132320 417309904 /System/Library/PrivateFrameworks/SkyLight.framework/Resources/WindowServer -daemon
  41948 129248 1867228832 /Applications/Google Chrome.app/Contents/Frameworks/Google Chrome Framework.framework/Versions/145.0.7632.45/Helpers/Google Chrome Helper (Renderer).app/Contents/MacOS/Google Chrome Helper (Renderer) --type=renderer --extension-process --origin-trial-disabled-features=CanvasTextNg|WebAssemblyCustomDescriptors --enable-webgpu-developer-features --lang=zh-CN --num-raster-threads=4 --enable-zero-copy --enable-gpu-memory-buffer-compositor-resources --enable-main-frame-before-activation --renderer-client-id=10626 --time-ticks-at-unix-epoch=-1760620831240172 --launch-time-ticks=10393135973854 --shared-files --metrics-shmem-handle=1752395122,r,9999981512442242536,11775304377617619254,2097152 --field-trial-handle=1718379636,r,14231862862103967463,12030647558940520661,262144 --variations-seed-version=20260211-170055.661000-production --trace-process-track-uuid=3190718943318558968 --seatbelt-client=140`
)

func TestHeadRunes(t *testing.T) {
	tests := []struct {
		name     string
		s        string
		n        int
		expected string
	}{
		{"normal", "hello", 3, "hel"},
		{"full", "hello", 5, "hello"},
		{"overflow", "hello", 10, "hello"},
		{"zero", "hello", 0, ""},
		{"empty", "", 5, ""},
		{"unicode", "你好世界", 2, "你好"},
		{"mixed", "a你b好c", 3, "a你b"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := HeadRunes(tt.s, tt.n)
			if got != tt.expected {
				t.Errorf("HeadRunes(%q, %d) = %q, want %q", tt.s, tt.n, got, tt.expected)
			}
		})
	}
}

func TestHeadLines(t *testing.T) {
	tests := []struct {
		name     string
		s        string
		n        int
		expected string
	}{
		{"normal", "a\nb\nc\nd", 2, "a\nb"},
		{"full", "a\nb\nc", 3, "a\nb\nc"},
		{"overflow", "a\nb", 10, "a\nb"},
		{"zero", "a\nb\nc", 0, ""},
		{"empty", "", 5, ""},
		{"single", "hello", 1, "hello"},
		{"single_overflow", "hello", 5, "hello"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := HeadLines(tt.s, tt.n, nil)
			if got != tt.expected {
				t.Errorf("HeadLines(%q, %d) = %q, want %q", tt.s, tt.n, got, tt.expected)
			}
		})
	}
}

func TestTailRunes(t *testing.T) {
	tests := []struct {
		name     string
		s        string
		n        int
		expected string
	}{
		{"normal", "hello", 3, "llo"},
		{"full", "hello", 5, "hello"},
		{"overflow", "hello", 10, "hello"},
		{"zero", "hello", 0, ""},
		{"empty", "", 5, ""},
		{"unicode", "你好世界", 2, "世界"},
		{"mixed", "a你b好c", 3, "b好c"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := TailRunes(tt.s, tt.n)
			if got != tt.expected {
				t.Errorf("TailRunes(%q, %d) = %q, want %q", tt.s, tt.n, got, tt.expected)
			}
		})
	}
}

func TestTailLines(t *testing.T) {
	tests := []struct {
		name     string
		s        string
		n        int
		expected string
	}{
		{"normal", "a\nb\nc\nd", 2, "c\nd"},
		{"full", "a\nb\nc", 3, "a\nb\nc"},
		{"overflow", "a\nb", 10, "a\nb"},
		{"zero", "a\nb\nc", 0, ""},
		{"empty", "", 5, ""},
		{"single", "hello", 1, "hello"},
		{"single_overflow", "hello", 5, "hello"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := TailLines(tt.s, tt.n)
			if got != tt.expected {
				t.Errorf("TailLines(%q, %d) = %q, want %q", tt.s, tt.n, got, tt.expected)
			}
		})
	}
}
