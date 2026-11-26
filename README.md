![dib_logo_small](https://github.comc/user-attachments/assets/85052a0c-e1d8-4357-84d1-296e6939e7f0)

Package dib wraps [boltdb/bolt](https://github.com/boltdb/bolt) to provide a storage backend for directory data. It is designed for use by [go-directory/dsa](https://github.com/go-directory/dsa).

This package does not implement any wire protocols such as LDAP, DAP, DISP, et al.,

## Status

The current state of this package is EXPERIMENTAL. It should not be used in mission-critical or production environments, and is prone to breaking changes at any time. There are some interesting long-term plans for this package, so it should continue to evolve and grow over time.

Contributions are most welcome.

## License

The dib package is released under the terms of the MIT license. See the repository root for applicable license files.

## Database

The package supports Ephemeral and Persistent database forms.

When operating in Persistent mode, the underlying database is an instance of bolt.DB is used. The importing application(s) do not directly interact with [bolt] contexts, as these are all layered in convenient abstraction.

When operating in Ephemeral mode, a map-based "mimicry" of a bolt.DB is used and is entirely contained in memory. While data is written to an Ephemeral database instance in the same manner as its Persistent counterpart, all content within an Ephemeral database instance is LOST when the process exits UNLESS it was otherwise preserved in some manner.

[boltdb/bolt](https://github.com/boltdb/bolt)-types are purely interface oriented:

 - `Database`
 - `Bucket`
 - `Cursor`
 - `Tx`

Actual instances are private and are of (functionally) like-design. This is done to make the interactions between ephemeral and persistent databases procedurally identical to the caller.

Some methods -- such as `Database.Batch` -- are only meaningful when used upon a persistent database. When used upon an ephemeral database, `Database.Update` is called instead.

Conversely, `Bucket.Sort` is only meaningful for ephemeral use cases, and will have no effect when used upon persistent instances.

### Persistent Databases

These are file-based, and are intended for real data that should survive restarts.

Aside from a few convenience methods this package affords the user, these databases are nothing more than a boltdb wrapped inside a private struct.

### Ephemeral Databases

These are intended for session-specific data, i.e.:

  - Runtime monitoring statistics
  - Runtime config abstractions
  - Published schemata
  - The Root DSE
  - Test DITs
  - As performance optimizer
    - EQUALITY, SUBSTR, PRESENCE indices for fast reads
    - Special object caching (i.e.: values -- which may or may not require initial processing -- that are accessed by the caller in high volume)

As these reside solely in memory, they are NOT appropriate for large data sets unless sufficient system memory is available. Use wisely.

## Stored Procedures

In cases where data is not stored in literal fashion, but instead is formulaic or procedural in nature, one can employ what is known as a "Stored Procedure". This allows the "wrapping" of a function -- whether dirt simple or supremely complex -- to be input as a kind of "faux database entry".  In turn, this keeps the read-focused API unchanged from the importer's perspective, while allowing so-called "dynamic functionality" to be input in place of a conventional value.

Consider the case of monitoring. A busy DSA that is monitored is going to require a LOT of incremental updates for counters, gauges and other metric types. If this data were stored in a database in a conventional manner, it would result in severe, measurable performance penalties due to constant, unending updates. 

Instead, consider the use of a basic "Counter" type that is pointer referenced:

```go
	// thread-safe counter
	type Counter struct {
		lock *sync.Mutex
		ct   uint64
	}

	// some methods
	func (r *Counter) Count() uint64 { ... returns r.ct value ... }
        func (r *Counter) Increment(n ...uint64) { ... lock r, incr. r.ct, unlock r ... }

	var myCounter = new(Counter) // *Counter
```

At the start of runtime, a counter not unlike that shown above is periodically incremented by the DSA with respect to whatever context is assigned to the counter, (e.g.: requests received, total number of login errors, etc.). This is not controlled by any individual, rather it is an autonomous process.

Consider how we add normal data to the database:

```go
	key := dib.EncodeKey(<BigEndianEntryID>,<attrOID>,<someValue>)
	tx.Bucket(name).PutKey(key) // key+value == key, no entry in "value column"

	// ... or in some cases ...

	key := dib.EncodeKey(<BigEndianEntryID>,<attrOID>,nil)
	value := []byte(<someValue>)
	tx.Bucket(name).Put(key,value) // value placed in actual "value column"
```

That's fine for static data, but real-life users need to be able to interact with **dynamic data** no differently than with conventional static literals. We not only want to declare these values in a filtered SearchRequest operations, but via CompareRequest operations as well.

So, we do this:

```go
	key := dib.EncodeKey(<BigEndianEntryID>,<attrOID>,nil)

	// value is a closure:
	tx.Bucket(name).PutDynamic(key, func(_ []byte) []byte{
		// naturally we need access to the pointer in question,
		// so steps will need to be taken in that regard.
		return []byte(strconv.FormatUint(myCounter.Count(), 10)) // base 10
	})
```

Now, when a standard query comes along for the ID/attr pair in question, the ***live value*** is returned. The caller won't know the difference, which is the whole point ;).

## Logging

Logging is disabled by default. To enable logging:

  - `go run` or `go build` with `-tags godir_debug_dib`, and ...
  - set `dib.LogLevel` to the appropriate additive value

Loglevels available:

  - `0`  (none, default)
  - `1`  (errors)
  - `2`  (warnings)
  - `4`  (trace)
  - `8`  (info)
  - `16` (more info)

For example, to enable errors, warnings, info and more info, set the `dib.LogLevel` variable to **27**.

Where DIB is used in busy production environments, logging should be disabled unless actually needed. If it absolutely must be enabled, try to limit your loglevels to errors only (1).

Callers/importers may use the logger for their own purposes. When built or run with `-tags godir_debug_dib`, see the `SetEventLogger` function.

Please note that the Go Directory Project maintainer(s) are still in the process of actually adding new emissions to each package, so keep in mind that debug output may not always be terribly helpful at this phase.
