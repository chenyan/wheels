package files

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"

	"github.com/chenyan/wheels/funcs/seqs"
)

const (
	probeSize = 1024
)

func ReadTextFile(path string) (string, error) {
	bs, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	// check if the file is binary
	if isBinary(seqs.Slice(bs, 0, probeSize)) {
		return "", errors.New("file is binary")
	}
	return string(bs), nil
}

func ReadTextLines(path string, from, to int) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	probe := make([]byte, probeSize)
	n, err := f.Read(probe)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if isBinary(probe[:n]) {
		return nil, errors.New("file is binary")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}

	if from < 1 {
		from = 1
	}
	if to < from {
		return []string{}, nil
	}

	lines := []string{}
	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		if lineNo < from {
			continue
		}
		if lineNo > to {
			break
		}
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

func isBinary(bs []byte) bool {
	return bytes.Contains(bs, []byte{0})
}
