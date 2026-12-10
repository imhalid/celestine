//go:build !android

package library

// MetaBases keeps the bases in a library file's meta, beside the sync's state.
type MetaBases struct{ Store *Store }

const baseMetaPrefix = "sync-base:"

func (m MetaBases) Base(name string) []byte          { return m.Store.Meta(baseMetaPrefix + name) }
func (m MetaBases) SetBase(name string, data []byte) { m.Store.SetMeta(baseMetaPrefix+name, data) }
func (m MetaBases) DropBase(name string)             { m.Store.DeleteMeta(baseMetaPrefix + name) }
