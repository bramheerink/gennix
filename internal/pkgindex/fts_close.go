package pkgindex

import "gennix/internal/fts"

// setFTS attaches a full-text index, unless the catalogue was closed while
// it was being built.
func (ix *Index) setFTS(x *fts.Index) {
	if ix.closed.Load() {
		x.Close()
		return
	}
	ix.fts.Store(x)
	if ix.closed.Load() { // closed meanwhile
		if x := ix.fts.Swap(nil); x != nil {
			x.Close()
		}
	}
}

// Close releases the catalogue's full-text index (once a newer catalogue
// replaced it). Searches still work: they read every entry instead.
func (ix *Index) Close() {
	if ix == nil {
		return
	}
	ix.closed.Store(true)
	if x := ix.fts.Swap(nil); x != nil {
		x.Close()
	}
}
