package app

import (
	"bytes"
	"net/http"
	"sync"
	"time"

	"bd2server/internal/client/skeleton"
)

// sceneFPS is the rate the story scene is sampled at; the page interpolates
// between samples, so it only needs to match the animator's key spacing.
const sceneFPS = 30

// storyScene is the launcher background: Valze's story cutscene, played
// once ("cut") and then repeated ("loop"), baked from the game's skeleton.
var storyScene struct {
	once sync.Once
	data []byte
	err  error
}

func bakeStoryScene() ([]byte, error) {
	skel, err := webFS.ReadFile("web/scene/valze.skel")
	if err != nil {
		return nil, err
	}
	atlas, err := webFS.ReadFile("web/scene/valze.atlas")
	if err != nil {
		return nil, err
	}
	scene, err := skeleton.Bake(skel, string(atlas), sceneFPS, skeleton.Clip{Name: "cut"}, skeleton.Clip{Name: "loop", Loop: true})
	if err != nil {
		return nil, err
	}
	return scene.MarshalBinary()
}

func serveStoryScene(w http.ResponseWriter, r *http.Request) {
	storyScene.once.Do(func() { storyScene.data, storyScene.err = bakeStoryScene() })
	if storyScene.err != nil {
		http.Error(w, "story scene unavailable: "+storyScene.err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "valze.bin", time.Time{}, bytes.NewReader(storyScene.data))
}
