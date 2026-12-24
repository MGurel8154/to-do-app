package main

import (
	"errors"
	"fmt"
)

var ErrNotFound = errors.New("bulunamadı")

// RuleError kullanıcının düzeltebileceği bir hatadır, örneğin "title_required".
type RuleError string

func (e RuleError) Error() string { return string(e) }

// status hataya uygun HTTP kodunu ve kullanıcıya gösterilecek kodu verir:
//
//	hata yok     -> 200, ""
//	ErrNotFound  -> 404, "not_found"
//	RuleError    -> 422, hatanın kendi metni
//	diğer        -> 500, "internal"
func status(err error) (int, string) {
	// TODO: burayı sen yaz.
	return 0, ""
}

func main() {
	show := func(err error, want string) {
		code, text := status(err)
		fmt.Printf("sonuç: %d %q   beklenen: %s\n", code, text, want)
	}
	show(nil, `200 ""`)
	show(fmt.Errorf("öğe okunurken: %w", ErrNotFound), `404 "not_found"`)
	show(fmt.Errorf("kaydederken: %w", RuleError("title_required")), `422 "title_required"`)
	show(errors.New("disk dolu"), `500 "internal"`)
}
