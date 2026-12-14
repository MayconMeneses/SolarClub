import type { AssetKind } from '@/shared/api/client'

export const assetKindLabel: Record<AssetKind, string> = {
  module: 'Módulo',
  inverter: 'Inversor',
  microinverter: 'Microinversor',
  battery: 'Bateria',
  meter: 'Medidor',
  other: 'Outro',
}
