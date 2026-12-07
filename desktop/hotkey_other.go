//go:build !darwin

package main

import "errors"

func keyBusy(string) error {
	return errors.New("быстрое окно есть только на Mac")
}
