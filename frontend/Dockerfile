# ── Stage 1: Build ──────────────────────────────────────────
FROM node:20-alpine AS builder

WORKDIR /app

# Install deps first (layer cache)
COPY package*.json ./
RUN npm ci --legacy-peer-deps

# Build
COPY . .
RUN npm run build:prod

# ── Stage 2: Serve with Nginx ─────────────────────────────────
FROM nginx:1.25-alpine

# Copy built app
COPY --from=builder /app/dist/invoice-system/browser /usr/share/nginx/html

# Nginx config: proxy /inventory/* → inventory-service, /billing/* → billing-service
COPY nginx.conf /etc/nginx/conf.d/default.conf

EXPOSE 80
CMD ["nginx", "-g", "daemon off;"]
