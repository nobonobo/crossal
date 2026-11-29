//go:build js && wasm

package utils

import (
	"fmt"
	"syscall/js"
)

// AwaitJS blocks the current goroutine until a JavaScript
// promise settles, returning its value or an error if it was
// rejected.
func AwaitJS(promise js.Value) (js.Value, error) {
	type result struct {
		value js.Value
		err   error
	}
	ch := make(chan result, 1)
	var onFulfilled, onRejected js.Func
	onFulfilled = js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		ch <- result{value: args[0]}
		return nil
	})
	onRejected = js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		ch <- result{err: fmt.Errorf("utils: js promise rejected: %s", args[0].Call("toString").String())}
		return nil
	})
	defer onFulfilled.Release()
	defer onRejected.Release()
	promise.Call("then", onFulfilled, onRejected)
	res := <-ch
	return res.value, res.err
}

// FetchBytes fetches a URL and returns the response body.
func FetchBytes(url string) ([]byte, error) {
	response, err := AwaitJS(js.Global().Call("fetch", url))
	if err != nil {
		return nil, err
	}
	arrayBuffer, err := AwaitJS(response.Call("arrayBuffer"))
	if err != nil {
		return nil, err
	}
	uint8Array := js.Global().Get("Uint8Array").New(arrayBuffer)
	data := make([]byte, uint8Array.Get("length").Int())
	js.CopyBytesToGo(data, uint8Array)
	return data, nil
}
