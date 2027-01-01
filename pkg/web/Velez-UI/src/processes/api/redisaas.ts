import {RedisAPI} from "@/app/api/velez/redis_api.pb"
import type {
    AddRedisNodeRequest,
    CreateRedisInstanceRequest,
} from "@/app/api/velez/redis_api.pb"
import {ApiService} from "@/processes/ApiService.ts"

class RedisService extends ApiService {
    listInstances() {
        return this.execute((init) => RedisAPI.ListRedisInstances({}, init))
    }

    createInstance(req: CreateRedisInstanceRequest) {
        return this.mutate((init) => RedisAPI.CreateRedisInstance(req, init))
    }

    dropInstance(name: string) {
        return this.mutate((init) => RedisAPI.DropRedisInstance({name}, init))
    }

    credentials(name: string) {
        return this.execute((init) => RedisAPI.GetRedisInstanceCredentials({name}, init))
    }

    addNode(req: AddRedisNodeRequest) {
        return this.mutate((init) => RedisAPI.AddRedisNode(req, init))
    }

    topology(name: string) {
        return this.execute((init) => RedisAPI.GetRedisTopology({name}, init))
    }
}

export const redisService = new RedisService()
