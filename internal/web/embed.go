package web

import "embed"

//go:embed index.html page.css tokens.css base.css
var site embed.FS

func File(name string) ([]byte, error) {
	return site.ReadFile(name)
}
