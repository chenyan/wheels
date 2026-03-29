package flow

import "os"

func CwdOrPanic() string {
	cwd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	return cwd
}

func CwdOr(defval string) string {
	cwd, err := os.Getwd()
	if err != nil {
		return defval
	}
	return cwd
}
