package main

import (
    "fmt"
    "os"
    "os/exec"
    "syscall"
)

func main() {
    // Command dispatcher handles two modes of operation
    switch os.Args[1] {
    case "run":
        run()     // Parent: set up namespaces and spawn child
    case "child":
        child()   // Child: configure container and run user command
    default:
        panic("Unknown command. Use: run <command>")
    }
}

func run() {
    fmt.Printf("Parent: Running %v as PID %d\n", os.Args[2:], os.Getpid())

    // Re-execute ourselves in new namespaces
    // /proc/self/exe ensures we run the same binary
    cmd := exec.Command("/proc/self/exe", append([]string{"child"}, os.Args[2:]...)...)
    cmd.Stdin = os.Stdin
    cmd.Stdout = os.Stdout
    cmd.Stderr = os.Stderr

    // Configure namespace isolation flags
    cmd.SysProcAttr = &syscall.SysProcAttr{
        Cloneflags: syscall.CLONE_NEWUTS |   // Isolate hostname
            syscall.CLONE_NEWPID |            // Isolate process IDs
            syscall.CLONE_NEWNS |             // Isolate mount points
            syscall.CLONE_NEWNET,             // Isolate network stack
        Unshareflags: syscall.CLONE_NEWNS,   // Make mounts private
    }

    must(cmd.Run())
}

func child() {
    fmt.Printf("Child: Running %v as PID %d\n", os.Args[2:], os.Getpid())

    // Set up resource limits via cgroups
    cg()

    // Set container hostname (only visible in this UTS namespace)
    must(syscall.Sethostname([]byte("container")))

    // Set up new root filesystem (chroot jail)
    must(syscall.Chroot("./rootfs"))
    must(os.Chdir("/"))

    // Mount /proc for process visibility inside the container
    must(syscall.Mount("proc", "proc", "proc", 0, ""))

    // Run the requested command inside the container
    cmd := exec.Command(os.Args[2], os.Args[3:]...)
    cmd.Stdin = os.Stdin
    cmd.Stdout = os.Stdout
    cmd.Stderr = os.Stderr

    must(cmd.Run())

    // Cleanup: unmount proc before exit
    must(syscall.Unmount("proc", 0))
}

func cg() {
    // Create cgroup directory for resource isolation
    cgroupPath := "/sys/fs/cgroup/minicontainer"
    os.MkdirAll(cgroupPath, 0755)

    // Memory limit: 100MB (prevents container from using excessive RAM)
    must(os.WriteFile(cgroupPath+"/memory.max", []byte("100000000"), 0700))

    // CPU limit: 50% of one core (50000 microseconds per 100000 microsecond period)
    must(os.WriteFile(cgroupPath+"/cpu.max", []byte("50000 100000"), 0700))

    // Add current process to cgroup (all children inherit this)
    must(os.WriteFile(cgroupPath+"/cgroup.procs", []byte(fmt.Sprintf("%d", os.Getpid())), 0700))
}

// must panics on error - keeps the main code clean
func must(err error) {
    if err != nil {
        panic(err)
    }
}