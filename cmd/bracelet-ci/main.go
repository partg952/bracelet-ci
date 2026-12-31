package main

import (
	"embed"
	"io/fs"

	brcli "bracelet-cicd/internal/bracelet-ci/cli"
	"bracelet-cicd/internal/bracelet-ci/server"
)

//go:embed docker-compose.yml
var embeddedCompose []byte

// The dashboard is a Vite build that lands in frontend_dist. Git tracks that
// directory only through a .gitkeep placeholder, so a fresh clone compiles
// without Node; `all:` is what makes the embed walk include the dotfile.
// `make dashboard` fills the directory with a real build, and the image build
// copies one in, which is what actually serves the dashboard.
//
//go:embed all:frontend_dist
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
