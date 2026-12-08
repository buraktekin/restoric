select count(*) = 1000 from customers
select count(*) = 20500 from orders
select not exists (select 1 from order_items i left join orders o on o.id = i.order_id where o.id is null)
