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
> curl -s http://<registry-domain>/v2/<repository-name>/tags/list


### setup containerd to trust local registry

>  **NOTE** won't work
> ```
> [host."http://localhost:5000"]
> capabilities = ["pull", "resolve", "push"]
> skip_verify = true
> ```
> add following to `/etc/containerd/certs.d/localcert

```
# Create directory for the registry
  sudo mkdir -p /etc/containerd/certs.d/172.17.0.2:5000

  # Create hosts.toml with proper format
  sudo tee /etc/containerd/certs.d/172.17.0.2:5000/hosts.toml << 'EOF'
  server = "http://172.17.0.2:5000"

  [host."http://172.17.0.2:5000"]
    capabilities = ["pull", "resolve", "push"]
    skip_verify = true
  EOF
```

inside `/etc/containerd-stargz-grpc/config.toml`
```
[resolver.host."172.17.0.2:5000"]
skip_verify = true
plain_http = true

```

## Installing estargz snapshotter


Follow instructions from, `https://github.com/containerd/stargz-snapshotter/blob/main/docs/INSTALL.md`


## Setting up required images

Once all the tasks have been completed run, `./setup.sh` which will download latest mistral image and generate stargz versions 

## Setting up Containerd to use Nvidia runtime

```
sudo nvidia-ctk runtime configure --runtime=containerd
```

## Adding insecure registries to docker

edit `/etc/docker/daemon.json`
```json
{
  "insecure-registries": ["172.17.0.2:5000"]
}
```

## Clearing `ctr`

`sudo ctr content ls -q | xargs -r sudo ctr content rm`
`sudo ctr images rm $(sudo ctr images ls -q)`

> Note: to clear snapshots, walk backwards removing the references checking which parent belongs to where
`sudo ctr snapshots rm $(sudo ctr snapshots ls -q)`

## Generating also report for,

network bandwidth during pulling
and the size the image takes after pulling