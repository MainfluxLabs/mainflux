// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

<<<<<<< HEAD
//go:build 386 || amd64p32 || (amd64 && (!darwin || !gc))
=======
//go:build 386 || amd64p32 || (amd64 && ((!darwin && !netbsd) || !gc))
>>>>>>> 104591c7979397b9f02c7640c5e8a4d22986f172

package cpu

func darwinSupportsAVX512() bool {
	panic("only implemented for gc && amd64 && darwin")
}
