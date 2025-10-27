# Steps 

We utilize `nerdctl` utility for most of our uses. Except for the image convert. As it still doesn't 
offer the `optimized` version.

`nerdctl` requires few additional dependencies that we download ourself,

- common cni plugins, for networking
- buildkitd for building images

> note, all commands for `nerdctl` are run using `sudo` for now. It is possible to setup rootless 
> but need more time for experimentation.