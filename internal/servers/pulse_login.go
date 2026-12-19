package servers

import (
	"slices"
	"strings"
)

// FollowBlock: почему за этим входом не проследить; пусто - можно. ssh не запускается.
func FollowBlock(alias string) string {
	if err := OffError(); err != nil {
		return err.Error()
	}
	logins, err := Logins()
	if err != nil {
		return "~/.ssh/config не читается"
	}
	i := slices.IndexFunc(logins, func(l Login) bool { return l.Alias == alias })
	switch {
	case i < 0:
		return "записи " + alias + " нет в ~/.ssh/config, а следить можно только за входом оттуда"
	case logins[i].Git:
		return alias + " - доступ к git, а не сервер"
	case logins[i].Off:
		return "вход " + alias + " отключен в tim, вернуть его можно в разделе Входы SSH"
	}
	list := List()
	if slices.ContainsFunc(list, func(l Listed) bool { return l.Alias == alias }) {
		return ""
	}
	why := "на эту машину tim ходит под другим именем"
	for _, l := range logins {
		if l.Address() != "" && l.Address() == logins[i].Address() && slices.ContainsFunc(list, func(o Listed) bool { return o.Alias == l.Alias }) {
			return why + ": " + l.Alias
		}
	}
	return why
}

// Leads: куда вход ведет, насколько это видно без ssh; пусто - записи нет.
func Leads(alias string) string {
	logins, _ := Logins()
	i := slices.IndexFunc(logins, func(l Login) bool { return l.Alias == alias })
	switch {
	case i < 0:
		return ""
	case logins[i].User == "" || logins[i].Address() == "":
		return "куда ведет, ssh скажет при запуске"
	case logins[i].Unsure:
		return strings.TrimSuffix(logins[i].where(), " (?)") + ", точно ssh скажет при запуске"
	}
	return logins[i].where()
}

func elsewhere(alias string) string {
	return "вход " + alias + " теперь ведет в другое место"
}

// EntryOf: как вход записан; пусто - записи нет.
func EntryOf(alias string) string {
	logins, err := Logins()
	i := slices.IndexFunc(logins, func(l Login) bool { return l.Alias == alias })
	if err != nil || i < 0 {
		return ""
	}
	return strings.Join([]string{logins[i].User, logins[i].Host, logins[i].Port}, "\n")
}

// changed: что стало со входом с начала наблюдения; пусто - ничего.
func changed(alias, listed string) string {
	if err := OffError(); err != nil {
		return err.Error()
	}
	switch now := EntryOf(alias); {
	case now == "":
		return "запись " + alias + " пропала из ~/.ssh/config или он не читается"
	case Off(alias):
		return "вход " + alias + " отключили в tim"
	case now != listed:
		return "вход " + alias + " изменили в ~/.ssh/config"
	}
	// Основным мог стать другой вход на ту же машину.
	return FollowBlock(alias)
}
