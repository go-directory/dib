package dib

import (
	"github.com/go-directory/dib/internal/bolt"
)

/*
eCursor implements a Cursor for traversing keys and values in an *[eBucket]
instance.
*/
type eCursor struct {
	store   *eDB
	bk      *eBucket
	keys    []string
	current int
	lock    *mutex
}

/*
Type returns 1, or 0 if uninitialized.
*/
func (r *eCursor) Type() int {
	if r.IsZero() {
		return 0
	}
	return 1
}

/*
Type returns 2, or 0 if uninitialized.
*/
func (r *pCursor) Type() int {
	var typ int
	if !r.IsZero() {
		typ = 2
	}
	return typ
}

/*
IsZero returns a Boolean value indicative of a nil receiver state.
*/
func (r *eCursor) IsZero() bool {
	return len(r.keys) == 0
}

/*
IsZero returns a Boolean value indicative of a nil receiver state.
*/
func (r *pCursor) IsZero() bool {
	return r == nil
}

/*
First returns the first key and value byte slices.
*/
func (r *eCursor) First() ([]byte, []byte) {
	label := llabel(r.Type())

	if r.IsZero() {
		emitT("[CURSOR] %s First: key=nil (?) val_len=0", label)
		return nil, nil
	}

	r.current = 0
	var (
		key  = r.keys[r.current]
		bkey = []byte(key)
		val  = r.bk.kv[key].([]byte)
		sp   bool
	)

	switch len(val) {
	case 1:
		switch val[0] {
		case 0x2:
			if fn, ok := r.bk.Tx().DB().(*eDB).sp[key]; ok {
				val = fn()
				sp = ok
			}
		}
	}

	emitT("[CURSOR] %s First: key=%q (%d) val_len=%d sp=%t",
		label, key, r.current, len(val), sp)

	return bkey, val
}

/*
Last returns the last (final) key and value byte slices.
*/
func (r *eCursor) Last() ([]byte, []byte) {
	r.current = len(r.keys) - 1

	var (
		key   = r.keys[r.current]
		bkey  = []byte(key)
		val   []byte
		sp    bool
		label = llabel(r.Type())
	)

	switch len(val) {
	case 1:
		switch val[0] {
		case 0x2:
			if fn, ok := r.bk.Tx().DB().(*eDB).sp[key]; ok {
				val = fn()
				sp = ok
			}
		}
	}

	emitT("[CURSOR] %s Last: key=%q (%d) val_len=%d sp=%t",
		label, key, r.current, len(val), sp)

	return bkey, val
}

func (r *eCursor) Delete() error {
	var err error
	label := llabel(r.Type())
	if !r.IsZero() {
		r.lock.Lock()
		defer r.lock.Unlock()

		k := r.keys[r.current]
		if r.bk.Tx().DB().(*eDB).sp != nil {
			emitT("[CURSOR] %s Delete: key=%q (%d) sp=true",
				label, k, r.current, r.current)
			delete(r.bk.Tx().DB().(*eDB).sp, k)
		}
		emitT("[CURSOR] %s Delete: key=%q (%d) sp=true",
			label, k, r.current)

		delete(r.bk.kv, k)
	}

	return err
}

/*
Seek returns the specified key and value byte slices.
*/
func (r *eCursor) Seek(key []byte) ([]byte, []byte) {
	label := llabel(r.Type())

	k := keyString(key)
	var K, V []byte
	for i, _key := range r.keys {
		if _key >= k {
			r.current = i
			K = key
			V = r.bk.kv[k].([]byte)
			var sp bool
			switch len(V) {
			case 1:
				switch V[0] {
				case 0x2:
					if fn, ok := r.bk.Tx().DB().(*eDB).sp[k]; ok {
						V = fn()
						sp = ok
					}
				}
			}
			emitT("[CURSOR] %s Seek: key=%q val_len=%d sp=%t",
				label, K, len(V), sp)
			break
		}
	}
	return K, V
}

/*
Next returns the next (subsequent) key and value byte slices.
*/
func (r *eCursor) Next() ([]byte, []byte) {
	label := llabel(r.Type())

	if r.IsZero() {
		emitT("[CURSOR] %s Next: key=nil (?) val_len=0", label)
		return nil, nil
	}

	r.current++
	if r.current >= len(r.keys) {
		emitT("[CURSOR] %s Next: key=nil (?) val_len=0", label)
		return nil, nil
	}
	var (
		key  = r.keys[r.current]
		bkey = []byte(key)
		val  = r.bk.kv[key].([]byte)
		sp   bool
	)

	switch len(val) {
	case 1:
		switch val[0] {
		case 0x2:
			if fn, ok := r.bk.Tx().DB().(*eDB).sp[key]; ok {
				val = fn()
				sp = ok
			}
		}
	}

	emitT("[CURSOR] %s Next: key=%q (%d) val_len=%d sp=%t",
		label, key, r.current, len(val), sp)

	return bkey, val
}

/*
Prev returns the previous (antecedent) key and value byte slices.
*/
func (r *eCursor) Prev() ([]byte, []byte) {
	label := llabel(r.Type())

	r.current--
	if r.current < 0 {
		emitT("[CURSOR] %s Prev: key=nil (?) val_len=0", label)
		return nil, nil
	}

	var (
		key  = r.keys[r.current]
		bkey = []byte(key)
		val  = r.bk.kv[key].([]byte)
		sp   bool
	)

	switch len(val) {
	case 1:
		switch val[0] {
		case 0x2:
			if fn, ok := r.bk.Tx().DB().(*eDB).sp[key]; ok {
				val = fn()
				sp = ok
			}
		}
	}

	emitT("[CURSOR] %s Prev: key=%q (%d) val_len=%d sp=%t",
		label, key, r.current, len(val), sp)

	return bkey, val
}

/*
Bucket returns the underlying instance of [Bucket] within the receiver
instance.
*/
func (r *eCursor) Bucket() Bucket {
	if !r.IsZero() {
		return r.bk
	}

	return &eBucket{lock: &mutex{}}
}

/*
pCursor implements a Cursor for traversing keys and values in a *[pBucket]
instance.
*/
type pCursor struct {
	c *bolt.Cursor
}

/*
First returns the first key and value byte slices.
*/
func (r *pCursor) First() ([]byte, []byte) {
	var k, v []byte
	if !r.IsZero() {
		if r.c != nil {
			var (
				sp    bool
				label = llabel(r.Type())
			)

			k, v = r.c.First()
			switch len(v) {
			case 1:
				switch v[0] {
				case 0x2:
					if fn, ok := r.Bucket().Tx().DB().(*pDB).sp[keyString(k)]; ok {
						v = fn()
						sp = ok
					}
				}
			}

			emitT("[CURSOR] %s First: key=%q val_len=%d sp=%t",
				label, k, len(v), sp)
		}
	}
	return k, v
}

/*
First returns the last (final) key and value byte slices.
*/
func (r *pCursor) Last() ([]byte, []byte) {
	var k, v []byte
	if !r.IsZero() {
		if r.c != nil {
			var (
				sp    bool
				label = llabel(r.Type())
			)

			k, v = r.c.Last()
			switch len(v) {
			case 1:
				switch v[0] {
				case 0x2:
					if fn, ok := r.Bucket().Tx().DB().(*pDB).sp[keyString(k)]; ok {
						v = fn()
						sp = ok
					}
				}
			}

			emitT("[CURSOR] %s Last: key=%q val_len=%d sp=%t",
				label, k, len(v), sp)
		}
	}
	return k, v
}

func (r *pCursor) Delete() error {
	var err error
	if !r.IsZero() {
		emitT("[CURSOR] %s Delete", llabel(r.Type()))
		err = r.c.Delete()
		emitErr(err)
	}
	return err
}

/*
Seek returns the specified key and value byte slices.
*/
func (r *pCursor) Seek(key []byte) ([]byte, []byte) {
	var k, v []byte
	if !r.IsZero() {
		if r.c != nil {
			var (
				label = llabel(r.Type())
				sp    bool
			)
			k, v = r.c.Seek(key)
			switch len(v) {
			case 1:
				switch v[0] {
				case 0x2:
					if fn, ok := r.Bucket().Tx().DB().(*pDB).sp[keyString(k)]; ok {
						v = fn()
						sp = ok
					}
				}
			}

			emitT("[CURSOR] %s Seek: key=%q val_len=%d sp=%t",
				label, k, len(v), sp)

		}
	}
	return k, v
}

/*
Next returns the next (subsequent) key and value byte slices.
*/
func (r *pCursor) Next() ([]byte, []byte) {
	var k, v []byte
	if !r.IsZero() {
		if r.c != nil {
			var (
				sp    bool
				label = llabel(r.Type())
			)

			k, v = r.c.Next()
			switch len(v) {
			case 1:
				switch v[0] {
				case 0x2:
					if fn, ok := r.Bucket().Tx().DB().(*pDB).sp[keyString(k)]; ok {
						v = fn()
						sp = ok
					}
				}
			}

			emitT("[CURSOR] %s Next: key=%q val_len=%d sp=%t",
				label, k, len(v), sp)

		}
	}
	return k, v
}

/*
Prev returns the previous (antecedent) key and value byte slices.
*/
func (r *pCursor) Prev() ([]byte, []byte) {
	var k, v []byte
	if !r.IsZero() {
		if r.c != nil {
			var (
				sp    bool
				label = llabel(r.Type())
			)

			k, v = r.c.Prev()
			switch len(v) {
			case 1:
				switch v[0] {
				case 0x2:
					if fn, ok := r.Bucket().Tx().DB().(*pDB).sp[keyString(k)]; ok {
						v = fn()
						sp = ok
					}
				}
			}

			emitT("[CURSOR] %s Prev: key=%q val_len=%d sp=%t",
				label, k, len(v), sp)

		}
	}
	return k, v
}

/*
Bucket returns the underlying instance of [Bucket] within the receiver
instance.
*/
func (r *pCursor) Bucket() Bucket {
	if !r.IsZero() {
		if r.c != nil {
			return &pBucket{bk: r.c.Bucket()}
		}
	}

	return &pBucket{}
}
