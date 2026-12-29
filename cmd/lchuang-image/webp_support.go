package main

// Official Go decoder. The pinned module version includes fixes for known
// malformed WebP canvas and size panics. Encoding is not provided by x/image.
import _ "golang.org/x/image/webp"
