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
	if err := board.Collect(dir, os.Stdin, time.Now()); err != nil {
		log.Print("InkPerch 采集失败: ", err)
	}
}
