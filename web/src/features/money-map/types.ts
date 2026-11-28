import type { components } from '@/shared/api/schema';

/** Money Map types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type MoneyMapHome = Schemas['MoneyMapHome'];
export type MoneyMapSectionSummary = Schemas['MoneyMapSectionSummary'];
export type MoneyMapSectionKey = MoneyMapSectionSummary['key'];
export type MoneyMapEntrySection = Schemas['MoneyMapEntry']['section'];
export type MoneyMapRelease = Schemas['MoneyMapRelease'];
export type MoneyMapState = MoneyMapRelease['state'];
export type MoneyMapRules = Schemas['MoneyMapRules'];
export type MoneyMapRulesInput = Schemas['MoneyMapRulesInput'];
export type MoneyMapContact = Schemas['MoneyMapContact'];
export type MoneyMapContactInput = Schemas['MoneyMapContactInput'];
export type MoneyMapRequest = Schemas['MoneyMapRequest'];
export type MoneyMapSection = Schemas['MoneyMapSection'];
export type MoneyMapEntry = Schemas['MoneyMapEntry'];
export type MoneyMapEntryInput = Schemas['MoneyMapEntryInput'];
export type MoneyMapFields = Schemas['MoneyMapFields'];
export type MoneyMapDecision = NonNullable<MoneyMapFields['decision']>;
export type MoneyMapLive = Schemas['MoneyMapLive'];
export type MoneyMapSourceType = NonNullable<MoneyMapEntry['source_type']>;
export type MoneyMapSourceOption = Schemas['MoneyMapSourceOption'];
export type MoneyMapLetter = Schemas['MoneyMapLetter'];
export type MoneyMapAccessEntry = Schemas['MoneyMapAccessEntry'];
export type MoneyMapAccessAction = MoneyMapAccessEntry['action'];
export type MoneyMapDocument = Schemas['MoneyMapDocument'];
export type MoneyMapDocSection = Schemas['MoneyMapDocSection'];
export type MoneyMapDocItem = Schemas['MoneyMapDocItem'];
export type MoneyMapTrustedPerson = Schemas['MoneyMapTrustedPerson'];
export type MoneyMapTrustedState = MoneyMapTrustedPerson['state'];
/** A friend who can be named a trusted contact (GET /connections). */
export type MoneyMapFriend = Schemas['PublicProfile'];
/** Sections that can pull records from Montra (GET /money-map/sources). */
export type MoneyMapPullSection = 'accounts' | 'liabilities' | 'recurring' | 'valuables';
