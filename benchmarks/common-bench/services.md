# Services to deploy

For each services,

    - we need a way to setup database
    - 

## Services

### Mysql

### Postgress
    

## SUT

### Wordpress

#### Dependencies: 
    - mysql

#### Autoscaling:
    The basic idea to autoscale a typical wordpress instance is by mounting the entire wordpress directory on an EFS or something similar. This allows new webserver instances to be booted up, each of them serving the same files.

#### Our approach:
    We can create a docker file, with all the files and not just the webserver. This way using estargz is more apparent, but we should definitely mention that this is not the only option.

### llambaedge/llama2-7b-cuda     
    
### MySql


### Postgres

### Code-server

### n8n

### tandoor

### forte

### paperless ngx

### private bin