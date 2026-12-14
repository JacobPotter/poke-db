FROM node:18-bookworm AS builder

WORKDIR /app

COPY package*.json ./
RUN npm ci

COPY . .

# The image tag (CI build arg), reported as Faro app.version.
ARG VERSION=dev
ENV VITE_APP_VERSION=$VERSION

RUN npm run build

FROM nginx:1.27-alpine

COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=builder /app/dist /usr/share/nginx/html

EXPOSE 80

CMD ["nginx", "-g", "daemon off;"]
