docker network create capture-map-net
docker network connect capture-map-net capture-map-lab
docker run -d --name capture-map-forwarder \
  --network capture-map-net \
  -p 127.0.0.1:5433:5433 \
  alpine/socat \
  TCP-LISTEN:5433,fork,reuseaddr TCP:capture-map-lab:5432