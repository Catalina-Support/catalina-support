# Development frontend: Node 24 LTS + the Angular project. The code is mounted as
# a volume from the machine (see dev.yml); node_modules lives in a named
# volume, which Docker fills with what this image installs.
FROM node:24-alpine

WORKDIR /app

COPY frontend/package*.json ./
RUN npm install

COPY frontend/ ./

EXPOSE 11001

CMD ["npm", "start", "--", "--host", "0.0.0.0", "--port", "11001"]
