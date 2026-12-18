package gui

import (
	"bytes"
	"math/rand"
	"slices"
	"time"

	"charm.land/log/v2"
	"fyne.io/fyne/v2/canvas"
	"github.com/mikeflynn/honeybearhoneypot/internal/gui/assets"
)

// Other Bear Ideas: Winking, More Looking, Concerned Looking, Blushing?, ...
var bears = Bears{
	{Name: "Happy", File: "bear_happy.jpg", Category: "standard", SubCategory: "idle"},
	{Name: "Look Left", File: "bear_look_left.jpg", Category: "standard", SubCategory: "idle"},
	{Name: "Look Right", File: "bear_look_right.jpg", Category: "standard", SubCategory: "idle"},
	{Name: "Surprised", File: "bear_surprised.jpg", Category: "standard", SubCategory: "react"},

	{Name: "Talking - Bored", File: "bear_talk_bored.jpg", Category: "standard", SubCategory: "talk", SkipFrames: 2},
	{Name: "Talking - QR", File: "bear_talk_qr.jpg", Category: "standard", SubCategory: "talk", SkipFrames: 3},
	{Name: "Talking - Rickroll", File: "bear_talk_rickroll.jpg", Category: "standard", SubCategory: "talk", SkipFrames: 3},
	{Name: "Talking - Hydrox", File: "bear_talk_hydrox.jpg", Category: "standard", SubCategory: "talk", SkipFrames: 3},
	{Name: "Talking - SSH", File: "bear_talk_ssh.jpg", Category: "standard", SubCategory: "talk", SkipFrames: 3},
	{Name: "Talking - Pot", File: "bear_talk_honeypot.jpg", Category: "standard", SubCategory: "talk", SkipFrames: 2},
	{Name: "Talking - Voices", File: "bear_talk_voices.jpg", Category: "standard", SubCategory: "talk", SkipFrames: 2},
	{Name: "Talking - Game", File: "bear_talk_game.jpg", Category: "standard", SubCategory: "talk", SkipFrames: 2},
	{Name: "Talking - Hack", File: "bear_talk_hack.jpg", Category: "standard", SubCategory: "talk", SkipFrames: 3},

	{Name: "Angry", File: "bear_angry.jpg", Category: "emote", SubCategory: "angry"},
	{Name: "Cool", File: "bear_cool.jpg", Category: "emote", SubCategory: "happy"},
	{Name: "Laughing", File: "bear_laughing.jpg", Category: "emote", SubCategory: "happy"},
	{Name: "Sad", File: "bear_sad.jpg", Category: "emote", SubCategory: "sad"},

	{Name: "Sleeping", File: "bear_sleeping.jpg", Category: "boot"},
	{Name: "Terminator", File: "bear_terminator.jpg", Category: "special"},

	// Glitch Bears
	{Name: "001", File: "bear_glitch_001.jpg", Category: "glitch"},
	{Name: "002", File: "bear_glitch_002.jpg", Category: "glitch"},
	{Name: "003", File: "bear_glitch_003.jpg", Category: "glitch"},
	{Name: "004", File: "bear_glitch_004.jpg", Category: "glitch"},
}

type Bear struct {
	Name        string
	File        string
	Category    string
	SubCategory string
	SkipFrames  int
	cache       *canvas.Image
}

func (b *Bear) FileData() ([]byte, error) {
	return assets.Images.ReadFile(b.File)
}

func (b *Bear) GetImage() *canvas.Image {
	if b.cache != nil {
		return b.cache
	}

	data, err := b.FileData()
	if err != nil {
		return nil
	}

	image := canvas.NewImageFromReader(bytes.NewReader(data), b.Name)
	image.FillMode = canvas.ImageFillStretch
	b.cache = image

	return image
}

type Bears []Bear

// GetBear returns a pointer into b (not a copy) so the per-bear image cache
// persists across lookups.
func (b Bears) GetBear(name string) *Bear {
	for i := range b {
		if b[i].Name == name {
			return &b[i]
		}
	}
	return nil
}

// GetBearByCategory returns a random bear matching the category (and any of
// the given subcategories). The result points into b so its image cache
// persists across lookups.
func (b Bears) GetBearByCategory(category string, subCategory ...string) *Bear {
	log.Debug("GetBearByCategory", "category", category, "subCategory", subCategory)

	var matches []*Bear
	for i := range b {
		bear := &b[i]
		if category == "" {
			matches = append(matches, bear)
		} else if bear.Category == category {
			if len(subCategory) > 0 && slices.Contains(subCategory, bear.SubCategory) {
				matches = append(matches, bear)
			} else if len(subCategory) == 0 || subCategory[0] == "" {
				matches = append(matches, bear)
			}
		}
	}

	// Return a single random bear
	if len(matches) > 0 {
		return matches[rand.Intn(len(matches))]
	}

	return nil
}

func getDurationSeconds(sec int) *time.Duration {
	if sec <= 0 {
		return nil
	}
	d := time.Duration(sec) * time.Second
	return &d
}
