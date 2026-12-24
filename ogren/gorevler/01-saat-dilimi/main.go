package main

import "fmt"

const layout = "2006-01-02T15:04"

// convert, local duvar saatini from bölgesinden to bölgesine çevirir.
func convert(local, from, to string) (string, error) {
	// TODO: burayı sen yaz.
	return "", nil
}

func main() {
	show := func(local, from, to, want string) {
		got, err := convert(local, from, to)
		fmt.Printf("%s %s -> %s\n  sonuç:    %q (hata: %v)\n  beklenen: %q\n", local, from, to, got, err, want)
	}
	show("2027-03-27T10:00", "Europe/Berlin", "Europe/Istanbul", "2027-03-27T12:00")
	show("2027-03-28T10:00", "Europe/Berlin", "Europe/Istanbul", "2027-03-28T11:00")
	show("2027-03-28T10:00", "Olmayan/Bolge", "Europe/Istanbul", "") // burada hata dolu olmalı
}
