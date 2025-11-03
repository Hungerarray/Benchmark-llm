# Steps 

We utilize `nerdctl` utility for most of our uses. Except for the image convert. As it still doesn't 
offer the `optimized` version.

`nerdctl` requires few additional dependencies that we download ourself,

- common cni plugins, for networking
- buildkitd for building images

> note, all commands for `nerdctl` are run using `sudo` for now. It is possible to setup rootless 
> but need more time for experimentation.

# Command to get password 

```
 aws --profile vtxcover ecr get-login-password --region ap-south-1 | sudo nerdctl login --username AWS --password-stdin 183017936378.dkr.ecr.ap-south-1.amazonaws.com
```

# adding gpus using ctr,

turns out the value on `--gpus`  actually calls out the device number, somehow, `nerdctl` where taking the correct device,
but the value for my system with single gpu is `--gpus 0` which means GPU device #0 and not 0 gpus. 

It seems `nerdctl` actually means add 1 gpu. and not gpu number 0.



### Temp scratch

# esgz

cat /var/lib/containerd/io.containerd.content.v1.content/blobs/sha256/1b0e8a258240679e20d61225b2d57bf16be8cdd01efebf674a279345bfe7b8a9  | jq


Right image. 
Run on cloud 
Network bandwidth - docker is giving 25 mbps vs estargz is doing 5 mbps