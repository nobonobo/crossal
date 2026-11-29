// Command basic plays an audio file through crossal.
//
// The same code runs natively (on miniaudio) and on the web
// (on wasmal / Web Audio): the file is loaded with
// utils.LoadAsset, decoded with DecodeAudioData and played
// by an AudioBufferSourceNode through a GainNode into the
// destination. Only the platform glue — how playback is
// started and monitored — differs, and that lives in
// crossal/utils (OnPlay, Monitor, KeepAlive).
//
// Native:
//
//	go run .
//
// Web: see the basic-web task in the repository Taskfile.
package main

import (
	"fmt"

	"github.com/nobonobo/crossal"
	"github.com/nobonobo/crossal/utils"
)

// assetName is the file played by this example, kept in
// ../assets: read from disk natively, and fetched relative
// to the page on the web (the examples folder is served as
// the document root).
const assetName = "../assets/rally-bgm.mp3"

func main() {
	utils.OnPlay(play)
	utils.KeepAlive()
}

func play() {
	ctx := crossal.NewAudioContext(crossal.AudioContextOptions{})
	if _, err := utils.Wait(ctx.Resume()); err != nil {
		fmt.Println("resume:", err)
		return
	}

	data, err := utils.LoadAsset(assetName)
	if err != nil {
		fmt.Println("load:", err)
		return
	}
	buffer, err := utils.Wait(ctx.DecodeAudioData(data))
	if err != nil {
		fmt.Println("decode:", err)
		return
	}
	fmt.Printf("playing %s (%.1fs, %.0f Hz, %d ch)\n",
		assetName, buffer.Duration(), buffer.SampleRate(), buffer.NumberOfChannels())

	source := ctx.CreateBufferSource()
	source.SetBuffer(buffer)

	gain := ctx.CreateGain()
	gain.Gain().SetValue(0.8)

	source.ConnectToNode(gain)
	gain.ConnectToNode(ctx.Destination())

	source.Start(0)
	utils.Monitor(ctx, source, buffer.Duration())
}
