// Loaded into Wine by check_windows_package.sh. ONNX Runtime uses the AMX
// instructions of a processor that has them. Windows allows that when they are
// first used; Linux wants to be asked, and Wine 9 does not ask, so the
// recognizer crashes there with "unexpected trap 0". 0x1023 is
// ARCH_REQ_XCOMP_PERM and 18 the tile data.
#include <sys/syscall.h>
#include <unistd.h>

__attribute__((constructor)) static void ask(void) { syscall(SYS_arch_prctl, 0x1023, 18); }
