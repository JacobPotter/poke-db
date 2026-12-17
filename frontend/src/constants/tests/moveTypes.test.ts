import {describe, expect, it} from "vitest";
import {groupMoveTypes} from "../moveTypes.ts";
import {MoveType} from "@/models/pokemon.ts";

const types = ["ice", "stellar", "dark", "unknown", "electric", "shadow", "bug"]
    .map((name, i): MoveType => ({id: i + 1, name}));

describe("groupMoveTypes", () => {
    it("sorts the regular types A–Z", () => {
        expect(groupMoveTypes(types).main.map(t => t.name)).toEqual(["bug", "dark", "electric", "ice"]);
    });

    it("puts Stellar, Shadow and Unknown in their own sorted group", () => {
        expect(groupMoveTypes(types).special.map(t => t.name)).toEqual(["shadow", "stellar", "unknown"]);
    });

    it("leaves the input untouched", () => {
        const input = [...types];
        groupMoveTypes(input);
        expect(input).toEqual(types);
    });
});
