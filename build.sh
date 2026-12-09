#!/bin/bash

read -p "Do you want to build from latest (y/n)? Check commit status if unknown." answer

if [[ "$answer" =~ ^[Yy]$ ]]; then
	echo "Building..."
	git pull --ff-only
	REVISION=$(git rev-parse --short HEAD) docker compose up -d --build
else
	echo "Exiting..."
	exit 0

fi

