package msm

import (
	"encoding/json"
	"fmt"
	"reflect"
	"runtime"
)

type CbPrint struct {
}

func funcname() string {
	pc := make([]uintptr, 15)
	n := runtime.Callers(2, pc)
	frames := runtime.CallersFrames(pc[:n])
	frame, _ := frames.Next()
	return frame.Function
}

func (f *CbPrint) NoTransition(fsm *FSMInstance, state State, source string, event Event) {
	eventType := reflect.TypeOf(event)
	eventMsg, _ := json.Marshal(event)
	fmt.Printf("\n------PRINT-----{\n")
	fmt.Printf("%v: %v\n", funcname(), fsm)
	fmt.Printf("--State: %v\n", state)
	fmt.Printf("--Event(%s,%s): %s\n", source, eventType, string(eventMsg))
	fmt.Printf("}-----PRINT-----\n")
}

func (f *CbPrint) ChangeState(fsm *FSMInstance, state State, source string, event Event, newState State) {
	eventType := reflect.TypeOf(event)
	eventMsg, _ := json.Marshal(event)
	fmt.Printf("\n------PRINT-----{\n")
	fmt.Printf("%v: %v\n", funcname(), fsm)
	fmt.Printf("--State: %v -> %v\n", state, newState)
	fmt.Printf("--Event(%s,%s): %s\n", source, eventType, string(eventMsg))
	fmt.Printf("}-----PRINT-----\n")
}

func (c *CbPrint) AutoMigrate() error {
	return nil
}
