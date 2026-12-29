//go:build !darwin && !windows && !(linux && !android)

package audio

import "errors"

var errNativeUnsupported = errors.New("audio: 当前平台不支持原生独占输出")

func openNativeOutput(StreamOptions, PCMFormat, renderFunc) (outStream, error) {
	return nil, errNativeUnsupported
}

func queryDeviceFormat(string) (rate, bits int, isFloat, ok bool) { return 0, 0, false, false }
