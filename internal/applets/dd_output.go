package applets

import "io"

// ddOutput is the writing half. With one block size a record goes out as it came in. With ibs
// and obs two sizes the records are gathered into blocks of obs, each written when it is full
// and the rest at the end, as busybox's dd does with its second buffer: `dd ibs=4 obs=8
// count=2` is "1+0 records out". Each record went out as it came, "0+2".
type ddOutput struct {
	sink    io.Writer
	size    int64
	gathers bool
	pending []byte
	written ddCounts
	// copied is how much has been written, and hole how much of the end of it was passed over as a
	// hole, under sparse, and not written.
	copied int64
	sparse bool
	hole   int64
}

func (o *ddOutput) write(record []byte) error {
	if !o.gathers {
		return o.put(record)
	}
	for len(record) > 0 {
		taken := min(len(record), int(o.size)-len(o.pending))
		o.pending, record = append(o.pending, record[:taken]...), record[taken:]
		if int64(len(o.pending)) == o.size {
			if err := o.put(o.pending); err != nil {
				return err
			}
			o.pending = o.pending[:0]
		}
	}
	return nil
}

// finish writes what was gathered short of a block, as a partial record, and gives a file that ends
// in a hole its length.
func (o *ddOutput) finish() error {
	if len(o.pending) > 0 {
		if err := o.put(o.pending); err != nil {
			return err
		}
	}
	if o.hole == 0 {
		return nil
	}
	end, err := o.sink.(io.Seeker).Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	return truncateAt(o.sink, end)
}

// put writes one record and counts it, whole when it is a block of obs.
func (o *ddOutput) put(record []byte) error {
	if err := o.emit(record); err != nil {
		return err
	}
	o.copied += int64(len(record))
	if int64(len(record)) == o.size {
		o.written.full++
	} else {
		o.written.partial++
	}
	return nil
}

// emit writes a record, or under conv=sparse moves past where one of NULs would be.
func (o *ddOutput) emit(record []byte) error {
	if seeker, ok := o.sink.(io.Seeker); ok && o.sparse && allZero(record) {
		if _, err := seeker.Seek(int64(len(record)), io.SeekCurrent); err == nil {
			o.hole = int64(len(record))
			return nil
		}
	}
	o.hole = 0
	_, err := o.sink.Write(record)
	return err
}
