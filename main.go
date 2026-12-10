package main

import (
	"log"

	"lanshare/internal/desktop"
	"lanshare/internal/lan"
)

func main() {
	if err := desktop.Run(lan.Discover); err != nil {
		log.Fatal(err)
	}
}
