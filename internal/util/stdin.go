package util

import (
	"bufio"
	"os"
)

// StdinLines reads all lines from standard input and returns them as a slice
// of strings. If an error occurs during reading, it is returned instead.
func StdinLines() ([]string, error) {
	var lines []string
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}
