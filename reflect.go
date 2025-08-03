package msm

import "reflect"

// ptr wraps the given value with pointer: V => *V, *V => **V, etc.
// https://github.com/a8m/reflect-examples#wrap-a-reflectvalue-with-pointer-t--t
func ptr(v reflect.Value) reflect.Value {
	pt := reflect.PointerTo(v.Type()) // create a *T type.
	pv := reflect.New(pt.Elem())      // create a reflect.Value of type *T.
	pv.Elem().Set(v)                  // sets pv to point to underlying value of v.
	return pv
}
