package main

import (
	"log"

	"hakolink/internal/desktop"
	"hakolink/internal/lan"
)

func main() {
	if err := desktop.Run(lan.Discover); err != nil {
		log.Fatal(err)
	}
}
