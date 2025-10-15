# Setting up system for benchmarking

> Note: the 

## Requirements
- `containerd`
- `runc`
- `git`
- `docker`

## Starting local docker registry

```
docker run -d --name registry \
  -p 5000:5000 \
  registry:2
```

### Checking image repositories in the local registry

```
curl -s http://localhost:5000/v2/_catalog
```

> Note: View tags in repository
> curl -s http://localhost:5000/v2/llama2-7b-cuda/tags/list


### setup containerd to trust local registry

```
[host."http://localhost:5000"]
capabilities = ["pull", "resolve", "push"]
skip_verify = true
```
add following to `/etc/containerd/certs.d/localcert

## Installing estargz snapshotter


Follow instructions from, `https://github.com/containerd/stargz-snapshotter/blob/main/docs/INSTALL.md`


## Setting up required images

Once all the tasks have been completed run, `./setup.sh` which will download latest mistral image and generate stargz versions 

## Setting up Containerd to use Nvidia runtime

```
sudo nvidia-ctk runtime configure --runtime=containerd
```