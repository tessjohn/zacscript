package main

// The first two fields live in the instance. Objects initialized in the same
// order share slot numbers, but no class retains dynamic keys after deletion.
type instanceFields struct {
	slots [2]struct {
		name  *ObjString
		value Value
	}
	overflow Table
}

func (f *instanceFields) Get(key Value) (Value, bool) {
	for i := range f.slots {
		if name := f.slots[i].name; name != nil && name.text == key.asString().text {
			return f.slots[i].value, true
		}
	}
	return f.overflow.Get(key)
}

func (f *instanceFields) Set(key, value Value) {
	name := key.asString()
	for i := range f.slots {
		if old := f.slots[i].name; old != nil && old.text == name.text {
			f.slots[i].value = value
			return
		}
	}
	// Once overflow exists a deleted slot must not hide an existing key.
	if f.overflow.count == 0 {
		for i := range f.slots {
			if f.slots[i].name == nil {
				f.slots[i].name, f.slots[i].value = name, value
				return
			}
		}
	}
	f.overflow.set(key, value, name.hash)
}

func (f *instanceFields) Delete(key Value) bool {
	for i := range f.slots {
		if name := f.slots[i].name; name != nil && name.text == key.asString().text {
			f.slots[i].name, f.slots[i].value = nil, Value{}
			return true
		}
	}
	return f.overflow.Delete(key)
}
