package main

import (
	"fmt"
	"net"
	"net/netip"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	tunSetInterface = 0x400454ca // TUNSETIFF
	tunMode         = 0x1001     // IFF_TUN | IFF_NO_PI
	interfaceName   = "eth0"
	tenantMTU       = 1400
)

// VM is a network namespace that takes the place of a microVM. It has its own
// kernel network stack, so TCP in it is real. It does not have its own kernel.
type VM struct {
	Port  *os.File
	tasks chan func()
}

// StartVM makes a namespace with one interface. Port gives the switch the
// packets that the namespace sends.
//
//	vm, err := StartVM(netip.MustParsePrefix("10.0.0.2/24"))
func StartVM(address netip.Prefix) (*VM, error) {
	vm := &VM{tasks: make(chan func())}
	started := make(chan error)
	go vm.runThread(address, started)
	return vm, <-started
}

// runThread does not unlock its thread. The thread stays in the namespace, and
// Go stops the thread when the goroutine ends.
func (v *VM) runThread(address netip.Prefix, started chan<- error) {
	runtime.LockOSThread()
	err := syscall.Unshare(syscall.CLONE_NEWNET)
	if err == nil {
		v.Port, err = openTUN()
	}
	if err == nil {
		err = configureInterface(address)
	}
	started <- err
	for task := range v.tasks {
		task()
	}
}

// Do runs a function in the namespace. A socket stays in the namespace where it
// was made, so only the code that opens a socket must run here.
func (v *VM) Do(task func()) {
	done := make(chan struct{})
	v.tasks <- func() { defer close(done); task() }
	<-done
}

func openTUN() (*os.File, error) {
	fd, err := syscall.Open("/dev/net/tun", syscall.O_RDWR|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open /dev/net/tun: %w", err)
	}
	request := newRequest()
	*(*uint16)(unsafe.Pointer(&request[16])) = tunMode
	if err := ioctl(fd, tunSetInterface, &request); err != nil {
		return nil, fmt.Errorf("make interface %s: %w", interfaceName, err)
	}
	return os.NewFile(uintptr(fd), "tun"), nil
}

func configureInterface(address netip.Prefix) error {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, 0)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	ip, mask := address.Addr().As4(), net.CIDRMask(address.Bits(), 32)
	mtu, flags := newRequest(), newRequest()
	*(*int32)(unsafe.Pointer(&mtu[16])) = tenantMTU
	*(*uint16)(unsafe.Pointer(&flags[16])) = syscall.IFF_UP
	ipRequest, maskRequest := addressRequest(ip[:]), addressRequest(mask)
	steps := []struct {
		code    uintptr
		request *[40]byte
	}{
		{syscall.SIOCSIFADDR, &ipRequest}, {syscall.SIOCSIFNETMASK, &maskRequest},
		{syscall.SIOCSIFMTU, &mtu}, {syscall.SIOCSIFFLAGS, &flags},
	}
	for _, step := range steps {
		if err := ioctl(fd, step.code, step.request); err != nil {
			return fmt.Errorf("configure %s with %s, request %#x: %w", interfaceName, address, step.code, err)
		}
	}
	return nil
}

func newRequest() (request [40]byte) {
	copy(request[:16], interfaceName)
	return request
}

func addressRequest(address []byte) [40]byte {
	request := newRequest()
	*(*uint16)(unsafe.Pointer(&request[16])) = syscall.AF_INET
	copy(request[20:24], address)
	return request
}

func ioctl(fd int, code uintptr, request *[40]byte) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), code, uintptr(unsafe.Pointer(request)))
	if errno != 0 {
		return errno
	}
	return nil
}
