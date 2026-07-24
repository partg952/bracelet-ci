package main

import (
	"embed"
	"io/fs"

	brcli "bracelet-cicd/internal/bracelet-ci/cli"
	"bracelet-cicd/internal/bracelet-ci/server"
)

//go:embed docker-compose.yml
var embeddedCompose []byte

//go:embed frontend_dist
var embeddedFrontend embed.FS

func main() {
	brcli.EmbeddedCompose = embeddedCompose

	fSub, err := fs.Sub(embeddedFrontend, "frontend_dist")
	if err != nil {
		panic(err)
	}
	server.EmbeddedFrontend = fSub

	brcli.Execute()
}
