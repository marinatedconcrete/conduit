#!/bin/bash
set -eu
dnf install --setopt=install_weak_deps=False -y gcc glibc-devel
dnf clean all
