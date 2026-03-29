package agentbrowser

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/chenyan/wheels/codec"
)

var (
	SleepTime = 1 * time.Second
	WithEnv   = false
	headers   = codec.JSONs(map[string]string{
		"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
	})
)

func FetchHTML(url string) (string, error) {
	out, err := runCommand(fmt.Sprintf("agent-browser --headers '%s' open %s", headers, url))
	time.Sleep(SleepTime)
	if err != nil {
		return "", err
	}
	// out, err = runCommand("agent-browser snapshot")
	// fmt.Println(out)
	// if err != nil {
	// 	return "", err
	// }
	out, err = runCommand("agent-browser get html html")
	if err != nil {
		return "", err
	}
	return out, nil
}

func runCommand(cmd string) (string, error) {
	cmdobj := exec.Command("bash", "-c", cmd)
	if WithEnv {
		cmdobj.Env = os.Environ()
	}
	var stdout, stderr bytes.Buffer
	cmdobj.Stdout = &stdout
	cmdobj.Stderr = &stderr
	err := cmdobj.Run()
	output := stdout.String() + stderr.String()
	return output, err
}
