//go:build !windows

package app

import "errors"

func copyLyricCardImage([]byte) error {
	return errors.New("当前系统暂不支持直接复制图片到剪贴板，请使用保存图片")
}
