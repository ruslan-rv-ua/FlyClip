---
type: C4 System
title: Windows OS
description: Host Windows operating system services
status: stable
groma:
  id: windows-os
  technology: Win32 API (user32.dll, kernel32.dll, shell32.dll)
---

Provides host platform capabilities invoked directly via pure-Go Win32 syscalls and standard library networking: system clipboard (CF_UNICODETEXT), notification area shell and popup menus, named mutex for single-instance enforcement, default browser launching, native error dialogs, user UI locale detection, and active IPv4 network interfaces.
