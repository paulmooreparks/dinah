package main

import (
	"reflect"
	"sync"
	"testing"
)

func TestFoundationDeferredServicesJoinInReverseOrder(t *testing.T) {
	var owner foundationStartupServices
	var order []int
	owner.keep(func() { order = append(order, 1) })
	entered, release := make(chan struct{}), make(chan struct{})
	owner.run(func() { close(entered); <-release })
	last := make(chan struct{})
	owner.keep(func() { order = append(order, 3); close(last) })
	<-entered
	var closers sync.WaitGroup
	closers.Add(2)
	for range 2 {
		go func() { defer closers.Done(); owner.close() }()
	}
	<-last
	done := make(chan struct{})
	go func() { closers.Wait(); close(done) }()
	select {
	case <-done:
		t.Fatal("shutdown returned before deferred work joined")
	default:
	}
	close(release)
	<-done
	owner.close()
	if !reflect.DeepEqual(order, []int{3, 1}) {
		t.Fatalf("cleanup order=%v", order)
	}
}
