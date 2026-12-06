module xbrowser

go 1.23

require (
	github.com/jchv/go-webview2 v0.0.0-20260205173254-56598839c808
	github.com/jchv/go-winloader v0.0.0-20250406163304-c1995be93bd1
	github.com/lxn/win v0.0.0-20210218163916-a377121e959e
	golang.org/x/sys v0.0.0-20210218145245-beda7e5e158e
)

replace golang.org/x/sys => github.com/golang/sys v0.20.0
replace github.com/jchv/go-webview2 => ./third_party/go-webview2
