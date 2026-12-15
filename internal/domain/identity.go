package domain

type Address struct {
	Type      string
	Entity    string
	CachedKey string
}

func (a Address) String() string {
	if a.CachedKey != "" {
		return a.CachedKey
	}
	return a.Type + ":" + a.Entity
}

func (a Address) Valid() bool {
	return a.Type != "" && a.Entity != ""
}
