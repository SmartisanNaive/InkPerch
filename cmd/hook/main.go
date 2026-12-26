package main

import (
	"inkperch/internal/board"
	"log"
	"os"
	"time"
)

func main() {
	dir := board.EventsDir()
	if d := os.Getenv("INKPERCH_HOME"); d != "" {
		dir = d
	}
	isAgy, err := board.CollectHook(dir, os.Stdin, time.Now())
	if err != nil {
		log.Print("InkPerch 采集失败: ", err)
	}
	if isAgy {
		_, _ = os.Stdout.WriteString("{}\n")
	}
}
